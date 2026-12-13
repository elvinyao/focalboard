// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import React from 'react'
import {Provider} from 'react-redux'
import {Router} from 'react-router-dom'
import {createMemoryHistory} from 'history'
import {fireEvent, render, screen, waitFor} from '@testing-library/react'
import '@testing-library/jest-dom'

import client from '../octoClient'
import {mockStateStore, wrapIntl} from '../testUtils'

import LoginPage from './loginPage'

function loginPage(config = {}, path = '/login') {
    const history = createMemoryHistory({initialEntries: [path]})
    const store = mockStateStore([], {users: {loggedIn: false}, clientConfig: {value: config}})
    render(wrapIntl(
        <Provider store={store}>
            <Router history={history}>
                <LoginPage/>
            </Router>
        </Provider>,
    ))
    return history
}

afterEach(() => {
    sessionStorage.clear()
    jest.restoreAllMocks()
})

test('only offers configured sign-in methods', () => {
    loginPage()
    expect(screen.getByRole('button', {name: 'Log in'})).toBeEnabled()
    expect(screen.queryByText(/LDAP|OIDC/)).toBeNull()
})

test('requests the local password separately from LDAP credentials', async () => {
    const login = jest.spyOn(client, 'externalLogin').
        mockResolvedValueOnce({flow: 'pending', email: 'me@example.org'}).
        mockRejectedValueOnce(new Error('failed'))
    loginPage({ldapEnabled: true})
    fireEvent.click(screen.getByText('Log in with LDAP'))
    fireEvent.change(screen.getByLabelText('Enter username'), {target: {value: 'me'}})
    fireEvent.change(screen.getByLabelText('Enter password'), {target: {value: 'directory'}})
    fireEvent.click(screen.getByRole('button', {name: 'Log in'}))
    const password = await screen.findByLabelText('Focalboard password')
    expect(password).toHaveValue('')
    expect(login).toHaveBeenCalledWith('ldap', {username: 'me', password: 'directory'})
    fireEvent.change(password, {target: {value: 'local'}})
    fireEvent.click(screen.getByRole('button', {name: 'Link account'}))
    expect(await screen.findByRole('alert')).toHaveTextContent('Login failed')
    expect(login).toHaveBeenLastCalledWith('link', {flow: 'pending', password: 'local'})
    expect(screen.queryByLabelText('Focalboard password')).toBeNull()
})

test('consumes the tab-specific OIDC flow and removes callback parameters', async () => {
    sessionStorage.setItem('focalboardOIDCFlow', 'pending')
    const login = jest.spyOn(client, 'externalLogin').mockResolvedValueOnce({flow: 'confirm', email: 'me@example.org'})
    const history = loginPage({oidcEnabled: true}, '/login/oidc?state=abc&code=xyz')
    await waitFor(() => expect(screen.getByText(/me@example.org/)).toBeInTheDocument())
    expect(login).toHaveBeenCalledTimes(1)
    expect(login).toHaveBeenCalledWith('oidc', {state: 'abc', code: 'xyz', flow: 'pending'})
    expect(sessionStorage.getItem('focalboardOIDCFlow')).toBeNull()
    expect(history.location.search).not.toContain('code')
})

test('rejects an OIDC callback without a matching browser flow', async () => {
    const login = jest.spyOn(client, 'externalLogin')
    loginPage({oidcEnabled: true}, '/login/oidc?code=xyz&state=abc')
    expect(await screen.findByRole('alert')).toHaveTextContent('Login failed')
    expect(screen.getByText('Log in with OIDC')).toBeEnabled()
    expect(login).not.toHaveBeenCalled()
})
