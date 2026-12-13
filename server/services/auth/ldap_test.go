package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/mattermost/ldap"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/focalboard/server/services/config"
)

type testDirectory struct {
	entries []*ldap.Entry
	filter  string
	binds   []string
}

func (d *testDirectory) Bind(dn, password string) error {
	d.binds = append(d.binds, dn)
	if (dn == "cn=reader" && password == "service") || (dn == "uid=test" && password == "user") {
		return nil
	}
	return errors.New("bind failed")
}

func (d *testDirectory) Search(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
	d.filter = req.Filter
	return &ldap.SearchResult{Entries: d.entries}, nil
}

func TestLDAP(t *testing.T) {
	cfg := &config.Configuration{
		LDAPURL: "ldaps://directory", LDAPBindDN: "cn=reader", LDAPBindPassword: "service",
		LDAPBaseDN: "dc=example", LDAPUsernameAttribute: "uid", LDAPEmailAttribute: "mail", LDAPIDAttribute: "objectGUID",
	}
	_, err := LoginLDAP(context.Background(), cfg, "test", "user")
	require.Error(t, err)
	cfg.LDAPEnabled = true
	cfg.LDAPURL = "ldap://directory"
	_, err = LoginLDAP(context.Background(), cfg, "test", "user")
	require.Error(t, err)
	cfg.LDAPURL = "ldaps://directory"

	entry := ldap.NewEntry("uid=test", map[string][]string{"mail": {"test@example.org"}, "objectGUID": {"\x00\xff"}})
	dir := &testDirectory{entries: []*ldap.Entry{entry}}
	id, err := authenticateLDAP(dir, cfg, "test*", "user")
	require.NoError(t, err)
	require.Equal(t, `(uid=test\2a)`, dir.filter)
	require.Equal(t, []string{"cn=reader", "uid=test"}, dir.binds)
	require.Equal(t, Identity{Provider: "ldap", Issuer: cfg.LDAPURL, Subject: "AP8", Email: "test@example.org"}, id)
	for _, password := range []string{"", "incorrect"} {
		_, err = authenticateLDAP(dir, cfg, "test", password)
		require.Error(t, err)
	}
	for _, entries := range [][]*ldap.Entry{nil, {entry, entry}, {ldap.NewEntry("uid=test", nil)}} {
		dir.entries = entries
		_, err = authenticateLDAP(dir, cfg, "test", "user")
		require.Error(t, err)
	}
}
