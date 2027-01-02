# The dashboard mock

The clickable mock the design in [../brief.md](../brief.md) was tested on.
It is the reference for layout and wording. It is not the product and no
code here is meant to be reused as is: it was written compactly, for a
throwaway.

## Try it

Open `index.html` in a browser. Nothing needs to be built or served. The
bar at the top switches between eight situations: working, needs your
answer, one is stuck, Conflux stopped, many at once, finished, finished
with problems, nothing yet.

The mock still says "stuck". The settled wording is "Blocked" and "Quiet"
(see [../items/d03-signs-of-life.md](../items/d03-signs-of-life.md)).

## What is real and what is fake

- The unit `manifest` is drawn from the event logs and reports of two
  real runs that added the manifest feature to Pantry (gxmas/pantry).
  `real-run.js` holds that data; `build-real.py` made it.
- Every other run is invented (`data.js`, `scenes.js`).
- Answering, pausing, resuming and stopping only change the page. Nothing
  is sent to Conflux. Reloading resets them.
- The conversation on a question's page is scripted. Only its suggested
  questions have replies.
- The desktop notification is an imitation in a corner of the page.
- The plain reasons for retries (`why.js`), the "In short" summaries and
  each choice's consequence (`scenes.js`) were written by hand. Phase 3
  of the backlog is about Conflux producing them.

## Files

| File | Holds |
|---|---|
| `index.html`, `style.css` | The page and its styles, in two themes |
| `app.js` | The pages: Home, a question, a run, the summary |
| `river.js` | The pipeline graph |
| `scenes.js`, `data.js`, `why.js` | The situations and their invented data |
| `real-run.js` | The two real runs, made by `build-real.py` |
| `build-real.py` | Reads a Conflux home and a unit folder and writes `real-run.js`. It only works on a machine that has those runs |
| `check.mjs` | Loads every page at two widths and tries the main interactions |
| `shots.mjs` | Writes a screenshot of each situation to `screenshots/` |
| `fonts/` | Alegreya Sans, under the SIL Open Font License 1.1 (`fonts/licenses/`) |

`check.mjs` and `shots.mjs` need Node 22 or later and a `brave` command
on the PATH; they drive it headless. Another Chromium-family browser
works if the command's name is changed at the top of each file.

```sh
node check.mjs              # ends with "JS errors: 0 layout problems: 0"
node shots.mjs              # every situation
node shots.mjs home ask-q   # only these
```
