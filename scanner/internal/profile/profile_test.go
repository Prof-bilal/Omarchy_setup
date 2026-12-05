package profile

import "testing"

func TestRepositoryValidation(t *testing.T) {
	for _, tc := range []struct{ remote, auth string }{
		{"git@example.org:team/repo.git", "ssh"},
		{"ssh://git@example.org:22/team/repo.git", "ssh"},
		{"https://example.org/team/repo.git", "https"},
		{"https://token@example.org/team/repo.git", ""},
		{"https://example.org/team/repo.git?access_token=secret", ""},
		{"ssh://git:password@example.org/team/repo.git", ""},
		{"ext::sh -c xyz", ""},
		{"-oProxyCommand=bad", ""},
	} {
		if got := RemoteAuth(tc.remote); got != tc.auth {
			t.Errorf("%q classified %q, want %q", tc.remote, got, tc.auth)
		}
	}
	for _, name := range []string{"../wallpaper.png", "backgrounds/../wallpaper.png", "C:\\wallpaper.png", "Projects/-repo"} {
		if SafePath(name) {
			t.Errorf("accepted unsafe path %q", name)
		}
	}
}
