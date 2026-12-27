# Contributing to cache

Thanks for helping! cache is BinX's memory cache: one shared by all the processes of a program, and one that a process keeps for itself.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it (a small program that shows it, `binx --version`, your system). Search the issues first; it may already be there. A security problem goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/cache/security/advisories/new) form, never a public issue.

## Pull requests

Every change comes with a test, and `./test.sh` passes: it runs the tests and requires every line of the package to run. A fixed bug keeps a test that fails without the fix. Three more runs find what one order of events can't:

```sh
binx test --seeds 200         # the processes in 200 other orders
binx test --sanitize owner    # each value is touched by its owner only
binx test                     # real cores, the real clock
```

Format with `binx fmt`, and say what changed in the README. A change that touches speed comes with the numbers of `bench/run.sh` before and after, on a computer that does nothing else.

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

This repository is licensed under the [Apache License, Version 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
