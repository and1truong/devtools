# ccweb frontend bundle

`make ccweb-web` (slice W3) writes the bundle of the shared frontend here. Everything in this
directory except this file is gitignored. The placeholder keeps the directory present so that
`go:embed` compiles on a fresh checkout; with only this file in it, `ccweb` refuses to start
("frontend not built: run make ccweb-web").
