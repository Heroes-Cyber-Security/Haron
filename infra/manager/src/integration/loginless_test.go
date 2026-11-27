package integration

import (
	"testing"

	"blockchain.hanz.dev/manager/types"
)

const sampleSessionID = "3f2504e0-4f89-41d3-9a0c-0305e82c3301"

func TestLoginlessGetMeAcceptsUUID(t *testing.T) {
	user := loginlessGetMe(sampleSessionID)

	if !user.IsValid() {
		t.Fatalf("expected a valid user, got %+v", user)
	}
	if user.Id != sampleSessionID {
		t.Errorf("id = %q, want %q", user.Id, sampleSessionID)
	}
	if want := "player-3f2504e0"; user.Name != want {
		t.Errorf("name = %q, want %q", user.Name, want)
	}
}

func TestLoginlessGetMeNormalisesNameForUppercaseID(t *testing.T) {
	user := loginlessGetMe("3F2504E0-4F89-41D3-9A0C-0305E82C3301")

	if !user.IsValid() {
		t.Fatalf("expected a valid user, got %+v", user)
	}
	if want := "player-3f2504e0"; user.Name != want {
		t.Errorf("name = %q, want %q", user.Name, want)
	}
}

func TestLoginlessGetMeTrimsWhitespace(t *testing.T) {
	user := loginlessGetMe("  " + sampleSessionID + "\n")

	if user.Id != sampleSessionID {
		t.Errorf("id = %q, want %q", user.Id, sampleSessionID)
	}
}

func TestLoginlessGetMeRejectsInvalidIDs(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"whitespace":    "   ",
		"not a uuid":    "player-one",
		"too short":     "3f2504e0",
		"truncated":     "3f2504e0-4f89-41d3-9a0c",
		"bad hex":       "3f2504e0-4f89-41d3-9a0c-0305e82c330g",
		"ctfd style":    "12345",
		"extra segment": "3f2504e0-4f89-41d3-9a0c-0305e82c3301-extra",
	}
	for name, sessionID := range cases {
		t.Run(name, func(t *testing.T) {
			user := loginlessGetMe(sessionID)
			if user.IsValid() {
				t.Fatalf("expected an invalid user for %q, got %+v", sessionID, user)
			}
			if user != (types.CTFUser{Name: "invalid"}) {
				t.Errorf("user = %+v, want the invalid placeholder", user)
			}
		})
	}
}

func TestLoginlessNameSuffixMatchesIDPrefix(t *testing.T) {
	// 8 characters out of a 32 character hex string, so two sessions that only
	// differ late in the id still get distinct names.
	first := loginlessGetMe("aaaaaaaa-0000-4000-8000-000000000001")
	second := loginlessGetMe("bbbbbbbb-0000-4000-8000-000000000001")

	if first.Name == second.Name {
		t.Errorf("expected distinct names, both were %q", first.Name)
	}
	if want := "player-aaaaaaaa"; first.Name != want {
		t.Errorf("name = %q, want %q", first.Name, want)
	}
}

func TestLoadCTFConfigAcceptsLoginlessWithoutBase(t *testing.T) {
	t.Setenv("CTF_PLATFORM", "loginless")
	t.Setenv("CTF_BASE", "")
	t.Setenv("CTFD_BASE", "")
	t.Setenv("RCTF_BASE", "")

	config, err := loadCTFConfig()
	if err != nil {
		t.Fatalf("loadCTFConfig returned error: %v", err)
	}
	if config.platform != platformLoginless {
		t.Errorf("platform = %q, want %q", config.platform, platformLoginless)
	}
	if config.baseURL != "" {
		t.Errorf("baseURL = %q, want empty", config.baseURL)
	}
}

func TestLoadCTFConfigIgnoresBaseForLoginless(t *testing.T) {
	t.Setenv("CTF_PLATFORM", "Loginless")
	t.Setenv("CTF_BASE", "https://ctfd.example.com")
	t.Setenv("CTFD_BASE", "https://ctfd.example.com")

	config, err := loadCTFConfig()
	if err != nil {
		t.Fatalf("loadCTFConfig returned error: %v", err)
	}
	if config.platform != platformLoginless {
		t.Errorf("platform = %q, want %q", config.platform, platformLoginless)
	}
	if config.baseURL != "" {
		t.Errorf("baseURL = %q, want empty even when CTF_BASE is set", config.baseURL)
	}
}
