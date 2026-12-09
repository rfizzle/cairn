---
version: 1.0
last_updated: 2026-11-02
---
# Service Authentication

This pattern is how one service proves who it is to another before the second service acts on a request. It serves [Least Privilege](../Principles/Least-Privilege.md).

## Problem

A service receives a request from another service. If it acts on the request because of where it came from, such as a network address, any component that reaches that address can use the service's access.

## Solution

Each service holds its own short-lived identity, issued by a central authority. The caller presents it with each request. The receiving service checks it, and then checks that this caller may make this request.

- The caller sends: its identity token, and the request. The token carries no permissions.
- The receiver keeps: the list of callers allowed to make each kind of request.
- Neither service stores another service's long-lived secret.

## Consequences

- A compromised service can act only as itself, and its token expires soon.
- Each service needs a way to get and renew its identity, which is one more component to run.
- Do not use it between two services that share one process and one owner; a function call is enough.
