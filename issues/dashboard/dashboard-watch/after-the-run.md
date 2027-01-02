# After the run: the maintainer's checks

Conflux can't do these. They are what is left of
[../verification.md](../verification.md) once the run is complete. Conflux
doesn't read this file.

1. **The real runs read back right.** `conflux dashboard --json` on your own
   Conflux home gives, for the two manifest runs: $18.32 and $2.78; eight and
   three items merged by the run; `pr06` three attempts and `pr08` two; one
   added item; result branch `conflux/manifest` for the first.
2. **Notifications.** With `notifiers: [browser]`: one each for a question
   asked and a run complete, none after a reload, and a click opens the
   question. With `desktop`, none from the browser.
3. **Linux container.** `make test-linux` passes, and `git diff
   dashboard-backlog..conflux/dashboard-watch -- go.mod` is empty.
4. **The design.** `make dashboard-screenshots`, then compare the pairs.
5. **Keyboard and contrast.** Reach every row, item and link without a mouse.
6. **The six questions of the brief**, answered from the page alone, on a
   fixture home and on a real run. Write down where you hesitated.

Then mark d01 to d05 done in `../items/`.
