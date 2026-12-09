# Security policy

## Supported versions

Only the latest release receives fixes, and the online demo always runs the
`main` branch.

From 0.36.0 on, each zip of a release comes with an attestation of where it
was built: by the release workflow of this repository, from the commit of
its tag. With the [GitHub CLI](https://cli.github.com/):

```sh
gh attestation verify igiveyouarendezvous-linux.zip --repo FrederickFrance/igiveyouarendezvous
```

## What can go wrong

The program reads local files and writes the ones it is asked to; it uses
no network and no server. The online demo is a static page: the program
runs in the browser, and sends nothing anywhere. The problems worth
reporting are therefore, for example:

- a problem or plan file that makes the program crash, hang or use memory
  without bound, or write somewhere other than the files it was given;
- a file, or a link of the demo (it holds a whole problem), whose content
  runs code in the page of the demo (names are displayed there);
- a schedule table (`-csv`) that a spreadsheet runs as a formula;
- a vulnerable dependency that the weekly `osv-scanner` run has not caught;
- a workflow of the repository (`.github/workflows/`) that a pull request or
  an issue could make run code of its own, or that leaves a token within
  reach.

## Report a vulnerability

Please do not open a public issue for a vulnerability: it would be known
before it is fixed. Use instead
[the private report of GitHub](https://github.com/FrederickFrance/igiveyouarendezvous/security/advisories/new)
("Report a vulnerability", in the Security tab). Without a GitHub account,
write to the maintainer on
[LinkedIn](https://www.linkedin.com/in/frederic-sauvage-rueangpanichpiban)
to agree on a way to send the details.

This is a personal project, maintained on free time: every report is read
and answered, as fast as possible, and a fix is published as a new release,
crediting the reporter if they wish.

Anything else, a bug, an idea, a rule the program cannot express, is
welcome in a [public issue](https://github.com/FrederickFrance/igiveyouarendezvous/issues/new/choose):
only a vulnerability needs the private report.
