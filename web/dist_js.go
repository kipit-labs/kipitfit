package web

import "testing/fstest"

// distFS holds an empty index in the demo (cmd/kipitfit/demo_js.go): the website serves its web app.
var distFS = fstest.MapFS{"dist/index.html": {}}
