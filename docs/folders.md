# Folders

Give a profile `dirs` in `~/.pz/config.yaml`, and it loads when you `cd` into one of them:

```yaml
profiles:
  acme:
    dirs: [~/src/acme]
```

<img src="assets/folders.svg" alt="cd into the acme folder unloads work and loads acme, and leaving it brings work back" width="480">

- The longest matching folder wins. Subfolders count too.
- **What you choose yourself wins.** After `pz use dev`, folders do not switch profiles until `pz off`.
- After `pz off` in a claimed folder, it stays off until you enter the folder again.
- Leaving brings back what was loaded before. Change that with `settings.on_leave`: `restore`, `default` or `keep`.

Next: [.env files](dotenv.md)
