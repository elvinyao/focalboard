// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import React, {useEffect, useState} from 'react'
import {useIntl} from 'react-intl'

import {Board} from '../blocks/board'
import client, {BoardWebhook, WebhookEditConflict, WebhookInput} from '../octoClient'

import Dialog from './dialog'

import './boardWebhooks.scss'

type Props = {
    board: Board
    onClose: () => void
}

const BoardWebhooks = ({board, onClose}: Props) => {
    const {formatMessage: t} = useIntl()
    const [hooks, setHooks] = useState<BoardWebhook[]>([])
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')
    const [tested, setTested] = useState('')
    const [draft, setDraft] = useState<WebhookInput>()
    const [editing, setEditing] = useState<BoardWebhook>()
    const [deleting, setDeleting] = useState('')
    const events = [
        ['card.created', t({id: 'Webhooks.created', defaultMessage: 'Card created'})],
        ['card.updated', t({id: 'Webhooks.updated', defaultMessage: 'Card updated'})],
        ['card.deleted', t({id: 'Webhooks.deleted', defaultMessage: 'Card deleted'})],
        ['comment.created', t({id: 'Webhooks.comment', defaultMessage: 'New comment'})],
    ]
    const json = t({id: 'Webhooks.json', defaultMessage: 'Generic JSON'})
    const chat = t({id: 'Webhooks.chat', defaultMessage: 'Mattermost / Slack message'})
    const cancel = t({id: 'Webhooks.cancel', defaultMessage: 'Cancel'})
    const remove = t({id: 'Webhooks.delete', defaultMessage: 'Delete'})

    const run = async (action: () => Promise<void>) => {
        setBusy(true)
        setError('')
        setTested('')
        try {
            await action()
        } catch {
            setError(t({id: 'Webhooks.error', defaultMessage: 'Request failed. Check your permissions, the allowed HTTPS hosts and the receiving service.'}))
        } finally {
            setBusy(false)
        }
    }
    const load = async () => setHooks(await client.boardWebhooks(board.id, 'GET'))
    useEffect(() => {
        run(load)
    }, [board.id])

    const edit = (hook?: BoardWebhook) => {
        setError('')
        setTested('')
        setDeleting('')
        setEditing(hook)
        setDraft({
            name: hook?.name || '',
            revision: hook?.revision,
            url: '',
            format: hook?.format || 'json',
            enabled: hook?.enabled ?? true,
            events: hook?.events || events.map(([id]) => id),
        })
    }
    const save = async () => {
        if (draft) {
            try {
                await client.boardWebhooks(board.id, editing ? 'PUT' : 'POST', editing ? `/${editing.id}` : '', draft)
            } catch (err) {
                if (!(err instanceof WebhookEditConflict)) {
                    throw err
                }
                setError(t({id: 'Webhooks.conflict', defaultMessage: 'This webhook was changed or deleted. Your changes were not saved. Check the updated list.'}))
            }
            setDraft(undefined)
            await load()
        }
    }

    return (
        <Dialog
            size='small'
            className='BoardWebhooks'
            title={<>{t({id: 'Webhooks.title', defaultMessage: 'Webhooks'})}</>}
            subtitle={<>{board.title}</>}
            onClose={onClose}
        >
            <div className='webhook-body'>
                {draft ? (
                    <form
                        onSubmit={(e) => {
                            e.preventDefault()
                            run(save)
                        }}
                    >
                        <label>
                            {t({id: 'Webhooks.name', defaultMessage: 'Name'})}
                            <input
                                required={true}
                                maxLength={100}
                                value={draft.name}
                                onChange={(e) => setDraft({...draft, name: e.target.value})}
                            />
                        </label>
                        <label>
                            {t({id: 'Webhooks.url', defaultMessage: 'HTTPS destination'})}
                            <input
                                type='url'
                                pattern='https://.+'
                                autoComplete='off'
                                required={!editing}
                                maxLength={4096}
                                placeholder={editing ? t({id: 'Webhooks.keepURL', defaultMessage: 'Leave blank to keep {host}'}, {host: editing.host}) : 'https://'}
                                value={draft.url}
                                onChange={(e) => setDraft({...draft, url: e.target.value})}
                            />
                        </label>
                        <label>
                            {t({id: 'Webhooks.format', defaultMessage: 'Message format'})}
                            <select
                                value={draft.format}
                                onChange={(e) => setDraft({...draft, format: e.target.value as BoardWebhook['format']})}
                            >
                                <option value='json'>{json}</option>
                                <option value='chat'>{chat}</option>
                            </select>
                        </label>
                        <fieldset>
                            <legend>{t({id: 'Webhooks.events', defaultMessage: 'Send on'})}</legend>
                            {events.map(([id, label]) => (
                                <label key={id}>
                                    <input
                                        type='checkbox'
                                        checked={draft.events.includes(id)}
                                        onChange={(e) => setDraft({...draft, events: e.target.checked ? [...draft.events, id] : draft.events.filter((event) => event !== id)})}
                                    />
                                    {label}
                                </label>
                            ))}
                        </fieldset>
                        <label>
                            {t({id: 'Webhooks.secret', defaultMessage: 'Signing secret (optional)'})}
                            <input
                                type='password'
                                autoComplete='new-password'
                                minLength={16}
                                maxLength={256}
                                value={draft.secret || ''}
                                placeholder={editing?.signed ? t({id: 'Webhooks.keepSecret', defaultMessage: 'Leave blank to keep the existing secret'}) : t({id: 'Webhooks.length', defaultMessage: 'At least 16 characters'})}
                                onChange={(e) => setDraft({...draft, secret: e.target.value || undefined})}
                            />
                        </label>
                        <label>
                            <input
                                type='checkbox'
                                checked={draft.enabled}
                                onChange={(e) => setDraft({...draft, enabled: e.target.checked})}
                            />
                            {t({id: 'Webhooks.enabled', defaultMessage: 'Enabled'})}
                        </label>
                        <div className='webhook-actions'>
                            <button
                                type='button'
                                disabled={busy}
                                onClick={() => {
                                    setDraft(undefined)
                                    setError('')
                                }}
                            >{cancel}</button>
                            <button
                                className='primary'
                                type='submit'
                                disabled={busy || !draft.events.length || !draft.name.trim()}
                            >{t({id: 'Webhooks.save', defaultMessage: 'Save'})}</button>
                        </div>
                    </form>
                ) : (
                    <>
                        <p>{t({id: 'Webhooks.notice', defaultMessage: 'Selected events send card titles and, for new comments, comment text to the destination.'})}</p>
                        {hooks.map((hook) => (
                            <section key={hook.id}>
                                <strong>{hook.name}</strong>
                                {!hook.enabled && <span>{t({id: 'Webhooks.paused', defaultMessage: 'Paused'})}</span>}
                                <p>{hook.host}{' · '}{hook.format === 'json' ? json : chat}</p>
                                <div className='webhook-actions'>
                                    {deleting === hook.id ? (
                                        <>
                                            {t({id: 'Webhooks.confirm', defaultMessage: 'Delete this webhook?'})}
                                            <button onClick={() => setDeleting('')}>{cancel}</button>
                                            <button
                                                disabled={busy}
                                                onClick={() => run(async () => {
                                                    await client.boardWebhooks(board.id, 'DELETE', `/${hook.id}`)
                                                    await load()
                                                })}
                                            >{remove}</button>
                                        </>
                                    ) : (
                                        <>
                                            <button
                                                disabled={busy}
                                                onClick={() => run(async () => {
                                                    await client.boardWebhooks(board.id, 'POST', `/${hook.id}/test`)
                                                    setTested(hook.id)
                                                })}
                                            >{tested === hook.id ? t({id: 'Webhooks.sent', defaultMessage: 'Test sent'}) : t({id: 'Webhooks.test', defaultMessage: 'Send test'})}</button>
                                            <button
                                                disabled={busy}
                                                onClick={() => edit(hook)}
                                            >{t({id: 'Webhooks.edit', defaultMessage: 'Edit'})}</button>
                                            <button
                                                disabled={busy}
                                                onClick={() => setDeleting(hook.id)}
                                            >{remove}</button>
                                        </>
                                    )}
                                </div>
                            </section>
                        ))}
                        <button
                            className='primary'
                            disabled={busy || hooks.length >= 10}
                            onClick={() => edit()}
                        >{t({id: 'Webhooks.add', defaultMessage: 'Add webhook'})}</button>
                    </>
                )}
                {error && <p role='alert'>{error}</p>}
            </div>
        </Dialog>
    )
}

export default BoardWebhooks
