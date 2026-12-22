package endpoints

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/github/gh-elm/internal/config"
	"github.com/github/gh-elm/internal/creds"
)

func newTestResolver(t *testing.T) *Resolver {
	t.Setenv("GH_ELM_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_ELM_CREDENTIAL_STORE", "file") // Force file backend to avoid real keyring.
	r, err := NewResolver()
	require.NoError(t, err, "NewResolver")
	return r
}

func TestSourcePrecedence(t *testing.T) {
	// Stored config + credentials are the lowest precedence.
	t.Setenv("GH_ELM_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_ELM_CREDENTIAL_STORE", "file") // Force file backend to avoid polluting real keyring.
	require.NoError(t, (&config.Config{SourceURL: "https://stored"}).Save())
	store, err := creds.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.Set(creds.SourceToken, "stored-token"))

	r, err := NewResolver()
	require.NoError(t, err)

	// Stored only.
	ep, err := r.Source("", "")
	require.NoError(t, err)
	assert.Equal(t, "https://stored/api/v3", ep.URL)
	assert.Equal(t, "stored-token", ep.Token)

	// Env overrides stored.
	t.Setenv(config.EnvSourceURL, "https://env")
	t.Setenv(config.EnvSourceToken, "env-token")
	ep, _ = r.Source("", "")
	assert.Equal(t, "https://env/api/v3", ep.URL, "env should override stored")
	assert.Equal(t, "env-token", ep.Token)

	// Flag overrides env.
	ep, _ = r.Source("https://flag", "flag-token")
	assert.Equal(t, "https://flag/api/v3", ep.URL, "flag should override env")
	assert.Equal(t, "flag-token", ep.Token)
}

func TestNormalizeSourceAPIURL(t *testing.T) {
	t.Run("adds the REST path to a GHES origin", func(t *testing.T) {
		assert.Equal(t, "https://ghes.example.com/api/v3", NormalizeSourceAPIURL("https://ghes.example.com"))
	})

	t.Run("preserves an explicit REST path", func(t *testing.T) {
		assert.Equal(t, "https://ghes.example.com/api/v3", NormalizeSourceAPIURL("https://ghes.example.com/api/v3"))
	})

	t.Run("normalizes whitespace and a bare host before adding the REST path", func(t *testing.T) {
		assert.Equal(t, "https://ghes.example.com/api/v3", NormalizeSourceAPIURL("  ghes.example.com/  "))
	})
}

func TestSourceNormalizesBareHost(t *testing.T) {
	r := newTestResolver(t)

	t.Run("adds scheme and REST path to a bare host", func(t *testing.T) {
		ep, err := r.Source("ghes.example.com", "tok")

		require.NoError(t, err)
		assert.Equal(t, "https://ghes.example.com/api/v3", ep.URL)
	})

	t.Run("preserves an explicit REST path", func(t *testing.T) {
		ep, err := r.Source("https://ghes.example.com/api/v3", "tok")

		require.NoError(t, err)
		assert.Equal(t, "https://ghes.example.com/api/v3", ep.URL)
	})

	t.Run("removes a trailing backslash", func(t *testing.T) {
		ep, err := r.Source("https://ghes.example.com\\", "tok")

		require.NoError(t, err)
		assert.Equal(t, "https://ghes.example.com/api/v3", ep.URL)
	})

	t.Run("removes an escaped trailing slash", func(t *testing.T) {
		ep, err := r.Source("https://ghes.example.com\\/", "tok")

		require.NoError(t, err)
		assert.Equal(t, "https://ghes.example.com/api/v3", ep.URL)
	})
}

func TestTargetPrecedence(t *testing.T) {
	t.Setenv("GH_ELM_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_ELM_CREDENTIAL_STORE", "file")
	require.NoError(t, (&config.Config{TargetURL: "https://stored.example.com"}).Save())
	store, err := creds.NewStore()
	require.NoError(t, err)
	require.NoError(t, store.Set(creds.TargetToken, "stored-token"))

	r, err := NewResolver()
	require.NoError(t, err)

	ep, err := r.Target("", "")
	require.NoError(t, err)
	assert.Equal(t, "https://api.stored.example.com", ep.URL)
	assert.Equal(t, "stored-token", ep.Token)

	t.Setenv(config.EnvTargetURL, "https://env.example.com")
	t.Setenv(config.EnvTargetToken, "target-env-token")
	ep, err = r.Target("", "")
	require.NoError(t, err)
	assert.Equal(t, "https://api.env.example.com", ep.URL)
	assert.Equal(t, "target-env-token", ep.Token)

	ep, err = r.Target("https://flag.example.com", "flag-token")
	require.NoError(t, err)
	assert.Equal(t, "https://api.flag.example.com", ep.URL)
	assert.Equal(t, "flag-token", ep.Token)
}

func TestNormalizeTargetAPIURL(t *testing.T) {
	t.Run("prefixes the hostname and preserves URL components", func(t *testing.T) {
		got := NormalizeTargetAPIURL(" https://user@staffship.blabla.com:8443/base?mode=test#fragment ")

		assert.Equal(t, "https://user@api.staffship.blabla.com:8443/base?mode=test#fragment", got)
	})

	t.Run("preserves an existing API label case insensitively", func(t *testing.T) {
		assert.Equal(t, "https://API.staffship.blabla.com", NormalizeTargetAPIURL("https://API.staffship.blabla.com"))
	})

	t.Run("normalizes a bare web hostname", func(t *testing.T) {
		assert.Equal(t, "https://api.staffship.blabla.com", NormalizeTargetAPIURL("staffship.blabla.com"))
	})

	t.Run("prefixes a hostname that only contains api elsewhere", func(t *testing.T) {
		assert.Equal(t, "https://api.staffship-api.blabla.com", NormalizeTargetAPIURL("https://staffship-api.blabla.com"))
	})

	t.Run("preserves local development endpoints", func(t *testing.T) {
		for _, raw := range []string{"http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080"} {
			assert.Equal(t, raw, NormalizeTargetAPIURL(raw))
		}
	})
}

func TestTargetNormalizesTrailingBackslash(t *testing.T) {
	r := newTestResolver(t)

	ep, err := r.Target("https://target.example.com\\", "tok")

	require.NoError(t, err)
	assert.Equal(t, "https://api.target.example.com", ep.URL)
}

func TestTargetAPIURLOverridePrecedence(t *testing.T) {
	r := newTestResolver(t)
	r.cfg.TargetURL = "https://tenant.example.com"
	t.Setenv(config.EnvTargetToken, "tok")

	cases := []struct {
		name, env, flagURL, flagAPIURLOverride, want string
	}{
		{"derived when nothing is set", "", "", "", "https://api.tenant.example.com"},
		{"env used verbatim", "https://proxy-api.example.net/", "", "", "https://proxy-api.example.net"},
		{"flag wins over env", "https://proxy-api.example.net", "", "https://flag-api.example.net", "https://flag-api.example.net"},
		{"explicit host ignores env", "https://proxy-api.example.net", "https://other.example.com", "", "https://api.other.example.com"},
		{"explicit host with flag API URL", "https://proxy-api.example.net", "https://other.example.com", "https://flag-api.example.net", "https://flag-api.example.net"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(config.EnvTargetAPIURLOverride, tc.env)
			ep, err := r.TargetWithAPIURLOverride(tc.flagURL, tc.flagAPIURLOverride, "")
			require.NoError(t, err)
			assert.Equal(t, tc.want, ep.URL)
		})
	}
}

func TestTargetAppliesEnvAPIURLOverride(t *testing.T) {
	r := newTestResolver(t)
	r.cfg.TargetURL = "https://tenant.example.com"
	t.Setenv(config.EnvTargetAPIURLOverride, "https://proxy-api.example.net")

	ep, err := r.Target("", "")
	require.NoError(t, err)
	assert.Equal(t, "https://proxy-api.example.net", ep.URL, "callers without a flag, such as migration create, use the env override")
}
