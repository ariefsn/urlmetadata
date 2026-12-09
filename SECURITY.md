# Security policy

This library fetches URLs that often come from untrusted users, so request-forgery (SSRF) bugs
matter most.

## Supported versions

Only the latest `v1.x` release gets security fixes.

## Reporting a vulnerability

Please do **not** open a public issue. Use GitHub's
[private vulnerability reporting](https://github.com/ariefsn/url-metadata/security/advisories/new)
and include:

- the URL or HTML that triggers the problem (or a minimal reproduction),
- what was fetched or exposed,
- the library version and Go version.

You should get an answer within 7 days.

## What the library protects against

With the default client (`SafeClient`), these are in scope:

- connections to loopback, private, link-local (including `169.254.169.254`), CGNAT,
  multicast and reserved addresses, checked after DNS resolution on every connection, including
  redirects;
- proxy environment variables (ignored, so the dial check cannot be bypassed);
- redirects to schemes other than http/https;
- unbounded responses: the document is capped at 1 MiB, manifests at 256 KiB, and probes at
  64 KiB.

If you pass your own `*http.Client`, you are responsible for its dial policy.
