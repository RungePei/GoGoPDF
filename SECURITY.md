# Security Policy

## Supported versions

Security fixes land on `main` and are distributed through the releases the
application's update check reads. Use the newest release.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's **Report a
vulnerability** button on the Security tab, or by contacting the maintainers
directly. Do not open a public issue for an exploitable bug.

Areas of particular interest:

- The online update chain: release fetching, download handling, proxy
  settings and installer execution.
- Local file opening and path handling, including documents opened from
  folders, sessions and drag-and-drop.
- Password storage and the platform credential store integration.

## Signing keys

Release update files are signed with a key pair whose private half is held by
the maintainers only; the public key is published in [`mygo.json`](mygo.json).
Report any suspicion that a published release was not produced by the
maintainers.
