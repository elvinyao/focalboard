// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import React, {useEffect, useState} from 'react'
import {Link, Redirect, useLocation, useHistory} from 'react-router-dom'
import {FormattedMessage, useIntl} from 'react-intl'

import {getClientConfig} from '../store/clientConfig'
import {useAppDispatch, useAppSelector} from '../store/hooks'
import {fetchMe, getLoggedIn} from '../store/users'

import Button from '../widgets/buttons/button'
import client, {ExternalLogin} from '../octoClient'
import './loginPage.scss'

const oidcFlow = 'focalboardOIDCFlow'
const oidcReturn = 'focalboardOIDCReturn'

const LoginPage = () => {
    const intl = useIntl()
    const config = useAppSelector(getClientConfig)
    const [ldap, setLDAP] = useState(false)
    const [link, setLink] = useState<{email: string, flow: string}>()
    const [busy, setBusy] = useState(false)
    const [username, setUsername] = useState('')
    const [password, setPassword] = useState('')
    const [errorMessage, setErrorMessage] = useState('')
    const dispatch = useAppDispatch()
    const loggedIn = useAppSelector<boolean|null>(getLoggedIn)
    const location = useLocation()
    const queryParams = new URLSearchParams(location.search)
    const history = useHistory()
    const callback = location.pathname === '/login/oidc'
    const returnPath = queryParams.get('r') || '/'
    const failed = intl.formatMessage({id: 'login.failed', defaultMessage: 'Login failed'})
    const externalFailed = intl.formatMessage({id: 'login.external-failed', defaultMessage: 'Login failed. Check your credentials and make sure you have a Focalboard account with the same email, then start again.'})

    const reset = (useLDAP = false) => {
        setLDAP(useLDAP)
        setLink(undefined)
        setUsername('')
        setPassword('')
        setErrorMessage('')
    }

    const finish = async (path: string) => {
        await dispatch(fetchMe())
        history.replace((/^\/(?![/\\])/).test(path) ? path : '/')
    }

    const externalLogin = async (action: ExternalLogin, data: Record<string, string>, path = returnPath) => {
        setBusy(true)
        setPassword('')
        try {
            const result = await client.externalLogin(action, data)
            if ('url' in result) {
                sessionStorage.setItem(oidcFlow, result.flow)
                sessionStorage.setItem(oidcReturn, path)
                window.location.assign(result.url)
            } else if ('email' in result) {
                reset()
                setLink(result)
            } else {
                client.token = result.token
                await finish(path)
            }
        } catch {
            reset()
            setErrorMessage(externalFailed)
        } finally {
            setBusy(false)
        }
    }

    useEffect(() => {
        if (!callback || loggedIn !== false) {
            return
        }
        const flow = sessionStorage.getItem(oidcFlow)
        const path = sessionStorage.getItem(oidcReturn) || '/'
        sessionStorage.removeItem(oidcFlow)
        sessionStorage.removeItem(oidcReturn)
        history.replace('/login?r=' + encodeURIComponent(path))
        const state = queryParams.get('state')
        const code = queryParams.get('code')
        if (!flow || !state || !code || queryParams.has('error')) {
            setErrorMessage(externalFailed)
            return
        }
        externalLogin('oidc', {flow, state, code}, path)
    }, [callback, loggedIn])

    const handleLogin = async (): Promise<void> => {
        if (busy || callback) {
            return
        }
        if (link) {
            await externalLogin('link', {flow: link.flow, password})
            return
        }
        if (ldap) {
            await externalLogin('ldap', {username, password})
            return
        }
        setBusy(true)
        try {
            if (await client.login(username, password)) {
                await finish(returnPath)
                return
            }
            setErrorMessage(failed)
        } catch {
            setErrorMessage(failed)
        } finally {
            setBusy(false)
        }
    }

    if (loggedIn && !busy) {
        return <Redirect to={'/'}/>
    }

    const passwordLabel = link ?
        intl.formatMessage({id: 'login.local-password', defaultMessage: 'Focalboard password'}) :
        intl.formatMessage({id: 'login.password', defaultMessage: 'Enter password'})
    const usernameLabel = intl.formatMessage({id: 'login.username', defaultMessage: 'Enter username'})
    const linkLabel = intl.formatMessage({id: 'login.link', defaultMessage: 'Link account'})
    const ldapLabel = intl.formatMessage({id: 'login.ldap', defaultMessage: 'Log in with LDAP'})
    const method = ldap ? 'ldap' : 'native'
    const title = ldap ? ldapLabel : intl.formatMessage({id: 'login.log-in-title', defaultMessage: 'Log in'})
    return (
        <div className='LoginPage'>
            <form
                key={link ? 'link' : method}
                onSubmit={(e: React.FormEvent) => {
                    e.preventDefault()
                    handleLogin()
                }}
            >
                <div className='title'>
                    {link ? linkLabel : title}
                </div>
                {link ? (
                    <p>
                        <FormattedMessage
                            id='login.confirm'
                            defaultMessage='Enter the existing Focalboard password for {email} to link this sign-in method.'
                            values={{email: link.email}}
                        />
                    </p>
                ) : (
                    <div className='username'>
                        <input
                            id='login-username'
                            placeholder={usernameLabel}
                            aria-label={usernameLabel}
                            autoComplete='username'
                            disabled={busy || callback}
                            required={true}
                            value={username}
                            onChange={(e) => {
                                setUsername(e.target.value)
                                setErrorMessage('')
                            }}
                        />
                    </div>
                )}
                <div className='password'>
                    <input
                        id='login-password'
                        type='password'
                        placeholder={passwordLabel}
                        aria-label={passwordLabel}
                        autoComplete='current-password'
                        disabled={busy || callback}
                        required={true}
                        value={password}
                        onChange={(e) => {
                            setPassword(e.target.value)
                            setErrorMessage('')
                        }}
                    />
                </div>
                <Button
                    filled={true}
                    submit={true}
                    disabled={busy || callback}
                >
                    {link ? linkLabel : intl.formatMessage({id: 'login.log-in-button', defaultMessage: 'Log in'})}
                </Button>
                {!link && !ldap && config.oidcEnabled &&
                    <Button
                        emphasis='secondary'
                        disabled={busy}
                        onClick={() => externalLogin('oidc-start', {})}
                    >
                        <FormattedMessage
                            id='login.oidc'
                            defaultMessage='Log in with OIDC'
                        />
                    </Button>}
                {!link && !ldap && config.ldapEnabled &&
                    <Button
                        emphasis='secondary'
                        disabled={busy}
                        onClick={() => reset(true)}
                    >
                        {ldapLabel}
                    </Button>}
                {(link || ldap) &&
                    <Button
                        disabled={busy}
                        onClick={() => reset()}
                    >
                        <FormattedMessage
                            id='login.back'
                            defaultMessage='Back to login'
                        />
                    </Button>}
            </form>
            {!link && !ldap && <Link to='/register'>
                <FormattedMessage
                    id='login.register-button'
                    defaultMessage={'or create an account if you don\'t have one'}
                />
            </Link>}
            {errorMessage &&
                <div
                    className='error'
                    role='alert'
                >
                    {errorMessage}
                </div>
            }
        </div>
    )
}

export default React.memo(LoginPage)
