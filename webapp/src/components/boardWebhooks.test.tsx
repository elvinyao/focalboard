// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import React from 'react'
import {fireEvent, render, screen, waitFor} from '@testing-library/react'
import '@testing-library/jest-dom'

import client, {BoardWebhook, WebhookEditConflict} from '../octoClient'
import {TestBlockFactory} from '../test/testBlockFactory'
import {wrapIntl} from '../testUtils'

import BoardWebhooks from './boardWebhooks'

const board = TestBlockFactory.createBoard()
const hook: BoardWebhook = {id: 'one', revision: 3, name: 'Alerts', host: 'chat.example.org', events: ['card.created'], format: 'chat', signed: true, enabled: true}

afterEach(() => jest.restoreAllMocks())

function renderSettings() {
    render(wrapIntl(
        <BoardWebhooks
            board={board}
            onClose={jest.fn()}
        />,
    ))
}

test('creates a chat destination with selected events only', async () => {
    const request = jest.spyOn(client, 'boardWebhooks').mockResolvedValue([])
    renderSettings()
    await waitFor(() => expect(screen.getByText('Add webhook')).toBeEnabled())
    fireEvent.click(screen.getByText('Add webhook'))
    fireEvent.change(screen.getByLabelText('Name'), {target: {value: 'Chat'}})
    fireEvent.change(screen.getByLabelText('HTTPS destination'), {target: {value: 'https://chat.example.org/post'}})
    fireEvent.change(screen.getByRole('combobox'), {target: {value: 'chat'}})
    fireEvent.click(screen.getByLabelText('New comment'))
    fireEvent.click(screen.getByText('Save'))
    await screen.findByText('Add webhook')
    expect(request).toHaveBeenCalledWith(board.id, 'POST', '', {
        name: 'Chat', url: 'https://chat.example.org/post', format: 'chat', enabled: true, events: ['card.created', 'card.updated', 'card.deleted'],
    })
})

test('tests, edits and deletes only the selected hook without exposing the URL or secret', async () => {
    const request = jest.spyOn(client, 'boardWebhooks').mockResolvedValue([hook])
    renderSettings()
    fireEvent.click(await screen.findByText('Send test'))
    await screen.findByText('Test sent')
    expect(request).toHaveBeenCalledWith(board.id, 'POST', '/one/test')
    fireEvent.click(screen.getByText('Edit'))
    expect(screen.getByLabelText('HTTPS destination')).toHaveValue('')
    expect(screen.getByLabelText('Signing secret (optional)')).toHaveValue('')
    fireEvent.change(screen.getByRole('combobox'), {target: {value: 'json'}})
    fireEvent.click(screen.getByLabelText('Enabled'))
    fireEvent.click(screen.getByText('Save'))
    await screen.findByText('Edit')
    expect(request).toHaveBeenCalledWith(board.id, 'PUT', '/one', {
        name: 'Alerts', revision: 3, url: '', format: 'json', enabled: false, events: ['card.created'],
    })
    fireEvent.click(screen.getByText('Delete'))
    expect(screen.getByText('Delete this webhook?')).toBeVisible()
    request.mockResolvedValue([])
    fireEvent.click(screen.getByText('Delete'))
    await waitFor(() => expect(screen.queryByText('Alerts')).toBeNull())
    expect(request).toHaveBeenCalledWith(board.id, 'DELETE', '/one')
})

test('refreshes a stale edit without silently retrying it', async () => {
    const request = jest.spyOn(client, 'boardWebhooks').
        mockResolvedValueOnce([hook]).
        mockRejectedValueOnce(new WebhookEditConflict()).
        mockResolvedValueOnce([{...hook, name: 'New destination', revision: 4}])
    renderSettings()
    fireEvent.click(await screen.findByText('Edit'))
    fireEvent.click(screen.getByText('Save'))
    expect(await screen.findByText('New destination')).toBeVisible()
    expect(screen.getByRole('alert')).toHaveTextContent('Your changes were not saved')
    expect(request).toHaveBeenCalledTimes(3)
})
