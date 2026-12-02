# Logo sources

`dog.svg` and `doghead.svg` are the source marks. The generated brand assets in
this folder are:

- `icon.svg`, `logo.svg` — the dog head on a blue app tile
- `favicon.svg` — just the puppy's head, no tile
- `banner.svg` — the full dog with the wordmark and sync motif
- `lockup.svg` and `lockup-dark.svg` — the head and wordmark on a transparent
  background, for light and dark themes

The app serves copies from `internal/web/static/brand/`. After editing anything
here, run:

```sh
./logos/sync.sh
```

That copies the generated files into the embedded static directory.
