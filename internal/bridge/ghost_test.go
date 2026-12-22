package bridge

import "testing"

func TestLocalAvatarRejectsAnythingOutsideUploads(t *testing.T) {
	if got, ok := localAvatar("http://forum", "./uploads/avatars/a.png?dateline=1"); !ok || got != "http://forum/uploads/avatars/a.png" {
		t.Errorf("local avatar = %q, %v", got, ok)
	}
	for _, bad := range []string{"http://127.0.0.1/x", "//evil/x", "./uploads/../inc/config.php", "./inc/config.php", ""} {
		if _, ok := localAvatar("http://forum", bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSealerBindsTokenToOwner(t *testing.T) {
	s, err := newSealer("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealed := s.seal("token", "@a:x")
	if got, err := s.open(sealed, "@a:x"); err != nil || got != "token" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := s.open(sealed, "@b:x"); err == nil {
		t.Fatal("token opened for another account")
	}
}
