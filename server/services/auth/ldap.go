package auth

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mattermost/ldap"

	"github.com/mattermost/focalboard/server/services/config"
)

var attributeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

type directory interface {
	Bind(string, string) error
	Search(*ldap.SearchRequest) (*ldap.SearchResult, error)
}

func LoginLDAP(ctx context.Context, cfg *config.Configuration, username, password string) (Identity, error) {
	u, err := url.Parse(cfg.LDAPURL)
	if !cfg.LDAPEnabled || err != nil || u.Scheme != "ldaps" || u.Hostname() == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return Identity{}, errors.New("invalid LDAPS configuration")
	}
	port := u.Port()
	if port == "" {
		port = "636"
	}
	dialer := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return Identity{}, err
	}
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return Identity{}, err
	}
	client := ldap.NewConn(conn, true)
	client.Start()
	defer client.Close()
	return authenticateLDAP(client, cfg, username, password)
}

func authenticateLDAP(client directory, cfg *config.Configuration, username, password string) (Identity, error) {
	if strings.TrimSpace(username) == "" || password == "" || cfg.LDAPBindDN == "" ||
		cfg.LDAPBindPassword == "" || cfg.LDAPBaseDN == "" || !attributeName.MatchString(cfg.LDAPUsernameAttribute) ||
		!attributeName.MatchString(cfg.LDAPEmailAttribute) || !attributeName.MatchString(cfg.LDAPIDAttribute) {
		return Identity{}, errors.New("missing LDAP parameters")
	}
	if err := client.Bind(cfg.LDAPBindDN, cfg.LDAPBindPassword); err != nil {
		return Identity{}, err
	}
	filter := "(" + cfg.LDAPUsernameAttribute + "=" + ldap.EscapeFilter(username) + ")"
	result, err := client.Search(ldap.NewSearchRequest(cfg.LDAPBaseDN, ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases, 2, 5, false, filter, []string{cfg.LDAPEmailAttribute, cfg.LDAPIDAttribute}, nil))
	if err != nil || len(result.Entries) != 1 {
		return Identity{}, errors.New("LDAP lookup failed")
	}
	entry := result.Entries[0]
	mails := entry.GetAttributeValues(cfg.LDAPEmailAttribute)
	ids := entry.GetRawAttributeValues(cfg.LDAPIDAttribute)
	if entry.DN == "" || len(mails) != 1 || !IsEmailValid(mails[0]) || len(ids) != 1 || len(ids[0]) == 0 {
		return Identity{}, errors.New("invalid LDAP attributes")
	}
	if err := client.Bind(entry.DN, password); err != nil {
		return Identity{}, err
	}
	return Identity{Provider: "ldap", Issuer: cfg.LDAPURL, Subject: base64.RawURLEncoding.EncodeToString(ids[0]), Email: mails[0]}, nil
}
