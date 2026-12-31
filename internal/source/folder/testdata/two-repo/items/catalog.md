---
repo: site
title: Catalog page
depends_on: [warnings]
touches: [src/Catalog/**, docs/catalog.md]
checks: ["npm test", "npm run lint"]
serial_with: [warnings]
done: true
---
## Goal
List the catalog on the site.

## Acceptance
The page lists every item.
