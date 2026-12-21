# Sync with git

```bash
pz link git@github.com:you/my-profiles.git   # first machine: commits and pushes ~/.pz
pz link git@github.com:you/my-profiles.git   # another machine: checks it out
pz push                                      # commit and push changes
pz pull                                      # get them, and see what to reload
```

> [!WARNING]
> Profiles often hold secrets. Use a **private** repo.

Profiles named `<name>.local` and your `.env` approvals stay on the machine.
