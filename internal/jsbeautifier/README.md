# jsbeautifier

A copy of the `jsbeautifier` package of
[ditashi/jsbeautifier-go](https://github.com/ditashi/jsbeautifier-go) (MIT, see
`LICENSE`), with one change: packed scripts are unpacked only when the
`eval_code` option is set, which it is not by default. urlquery.net formats
scripts the same way, so `report diff --beautify` matches its diffs.
