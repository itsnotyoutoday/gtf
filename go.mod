module github.com/itsnotyoutoday/gtf

go 1.24

require (
	github.com/coder/websocket v1.8.15
	github.com/itsnotyoutoday/cmcp/sdks/go v0.0.0-00010101000000-000000000000
	github.com/itsnotyoutoday/gtfparser v0.0.12
	golang.org/x/crypto v0.33.0
	golang.org/x/image v0.24.0
	golang.org/x/sys v0.31.0
	golang.org/x/term v0.30.0
)

// until the cmcp repo is tagged: resolve the shared SDK from the sibling directory
replace github.com/itsnotyoutoday/cmcp/sdks/go => ../cmcp/sdks/go
