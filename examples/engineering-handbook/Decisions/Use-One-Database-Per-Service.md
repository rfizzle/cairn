---
version: 1.0
last_updated: 2026-11-02
---
# Use One Database Per Service

This decision records that each service owns its own database and no other service reads or writes it directly. It uses the terms in the [Glossary](../Glossary/Glossary.md).

## Context

Several services had grown to share one database. A schema change by one team broke queries of another, and each release needed agreement across teams. We needed a rule that let a team change and release its service alone.

## Options

- One shared database for all services. It is simple to set up, and joins across services are cheap.
- One database per service. Each team controls its own schema and release.
- One database server with a separate schema for each service. This is a half step, and nothing stops one service from reading another's schema.

A shared database was set aside because one team's schema change would block every other team's release.

## Decision

Each service owns its database, and other services reach its data only through its interface. The choice follows the value [Own What You Ship](../Values/Own-What-You-Ship.md) and the standard [Code Review](../Standards/Code-Review.md), which lets one team approve a change to its own service.

## Consequences

Teams change and release their services alone. A fault in one database no longer stops every service.

The cost is that a report that joins two services now needs a copy of the data, which takes a pipeline to maintain. Look at this decision again if more than three reports need data from two services.
