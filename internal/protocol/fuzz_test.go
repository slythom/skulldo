package protocol

import (
	"errors"
	"testing"
)

func FuzzProtocolDecode(f *testing.F) {
	f.Add([]byte(`{"type":"hello","protocol":1}`))
	f.Add([]byte(`{"type":"register","username":"alice","email":"alice@example.com","password":"correct-horse-battery"}`))
	f.Add([]byte(`{"type":"action","action":"StartChallenge","args":{"n":3}}`))
	f.Add([]byte(`{"type":"create_room","rules":{"last_chance_disc":true}}`))
	f.Add([]byte(`{"type":"welcome","protocol":1,"account":{"username":"alice","email":"alice@example.com"}}`))
	f.Add([]byte(`{"type":"event","seq":1,"event":{"kind":"DiscRevealed","challenger":1,"owner":2,"disc":"skull"}}`))
	f.Add([]byte(`{"type":"view","seq":1,"view":{}}`))
	f.Add([]byte(`{"type":"error","code":"ILLEGAL_ACTION","message":"bad"}`))
	f.Add([]byte(`not json`))
	f.Add([]byte(`{"type":"future","x":1}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		if _, err := DecodeClient(data); err != nil {
			if _, ok := errors.AsType[*ErrorMessage](err); !ok {
				t.Fatalf("DecodeClient returned non-protocol error: %T %v", err, err)
			}
		}
		if _, err := DecodeServer(data); err != nil {
			if _, ok := errors.AsType[*ErrorMessage](err); !ok {
				t.Fatalf("DecodeServer returned non-protocol error: %T %v", err, err)
			}
		}
	})
}
