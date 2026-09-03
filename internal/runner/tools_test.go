package runner

import "testing"

func TestVerifyTools(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	statuses, err := VerifyTools(client, []string{"sh"}, []string{"definitely-not-a-real-tool-xyz"})
	if err != nil {
		t.Fatalf("VerifyTools: %v", err)
	}
	if len(statuses) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(statuses))
	}
	if !statuses[0].Found || !statuses[0].Required {
		t.Errorf("sh should be found and required: %+v", statuses[0])
	}
	if statuses[1].Found || statuses[1].Required {
		t.Errorf("bogus optional tool should be not found, not required: %+v", statuses[1])
	}
}

func TestVerifyTools_MissingRequired(t *testing.T) {
	srv := startTestServer(t)
	client := srv.dial(t)

	if _, err := VerifyTools(client, []string{"definitely-not-a-real-tool-xyz"}, nil); err == nil {
		t.Fatal("expected error when a required tool is missing")
	}
}
