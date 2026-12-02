# Security policy

This example handles ShieldNet keys and runs a device that answers the
network, so we treat a weakness in it as a security issue. Thank you for
reporting one responsibly.

## Reporting a vulnerability

**Do not open a public issue, pull request or discussion for a vulnerability.**
Report it privately through GitHub's private vulnerability reporting: open the
repository's **Security** tab and choose **Report a vulnerability**. Only the
maintainers see the report, and we can discuss it, prepare a fix and publish an
advisory there before the details become public.

Please include:

- the commit, and the program or file;
- what an attacker can do, and from where (on the network without the keys,
  as an admitted sender, from a web page in the device machine's browser, ...);
- the steps, input or proof of concept that reproduces it;
- the impact as you understand it, and any fix you suggest.

We aim to acknowledge a report within a few working days, to keep you informed
while we investigate and fix it, and to credit you in the advisory unless you
prefer otherwise. Please give us a reasonable time to release a fix before
disclosing the issue publicly.

## Scope

In scope: the code in this repository, in particular

- key handling: provisioning, the key files and their mode check, and key
  material left in memory;
- the device: how it parses and answers commands, and the panel's bounds;
- the viewer: its HTTP server and the page it serves;
- the sender: how it handles the device's answers.

Out of scope:

- weaknesses in goshieldnet, which are reported to
  [goshieldnet](https://github.com/shieldled/goshieldnet), and in the protocol
  itself, which are reported to
  [shieldnet-protocol](https://github.com/shieldled/shieldnet-protocol) (report
  them there the same way);
- vulnerabilities in other dependencies, ffmpeg included, unless this
  repository uses them unsafely (report those upstream);
- `-same-host-demo`, which turns off the own-address check and is documented as
  demo only;
- the viewer on an address other than the default 127.0.0.1, which is
  documented as for a trusted network only;
- denial of service by flooding the network;
- attacks that need the PSK, or the device's `k_dev` against that device.

## Dependencies

Dependabot opens weekly pull requests for the Go modules and the GitHub
Actions. govulncheck, which reports the known vulnerabilities this code can
reach, runs in CI on every change and once a week.

## Supported versions

Security fixes go into the `main` branch.
