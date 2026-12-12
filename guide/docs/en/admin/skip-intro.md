# ⏭ Skip intro

Delos can find where each episode's **intro** (the opening theme) and **end credits** are, so viewers get a **⏭ Skip intro** button and, at the credits, **⏭ Next episode**. Nothing runs by itself: an admin starts it for one series at a time.

## Find them for a series {#find-them}

1. Open the series page. Admins see a line **⏭ Skip intro: …** under the series (*not looked for yet*, or how many episodes have them).
2. Click **Find intros & credits…**, then **Find intros & credits**. In the phone and desktop apps: **⏭** at the top of the series (admins).
3. Watch it go: *Reading 3 of 10 — S01E03…*, then *Comparing…*, then a log of what it found, one line per episode.
4. The table below lists every episode with **Intro from**, **to** and **Credits from**. Check one: play the episode and watch for the button.

You can close the box while it runs; open it again to see where it got to. One series runs at a time.

## How it finds them {#how}

It listens instead of guessing times. It reads the sound of each episode's **first 10 minutes** and **last 6 minutes** and makes an *audio fingerprint* of it. The opening theme sounds the same in every episode, even when it starts at a different time after a cold open, so the part two episodes share near the start is the intro and the part they share near the end is the credits. Each episode is compared with the next two.

- It needs **at least 2 episodes** of the series, with sound.
- An episode where nothing matches (a special, a pilot without the theme) gets nothing, and simply has no button.
- Cost: ffmpeg reads only the sound of those 16 minutes, one episode at a time, at the **lowest CPU and disk priority**, so people watching don't notice. About 5–10 seconds per episode.

## Find one episode again {#one-episode}

**🔍** on an episode's row finds just that one: it reads that episode and up to four around it (two before, two after; more from one side at the start or end of a series), compares them, and changes only that episode. Use it for an episode added later, or one that came out wrong.

It replaces that episode's times, also ones set by hand. If nothing matches, it keeps what the episode had.

## Fix one by hand {#by-hand}

In the table, type the times as **minutes:seconds** (`1:05`, or `1:05.5`) and click **Save**. Leave a box empty for *none*. **✕** clears that episode.

Times you set by hand show *set by hand*, and **Find intros & credits** keeps them — unless you tick **also redo the ones set by hand**.

## Where it's kept {#where-it-is-kept}

In `intro.json` in the data folder, by file path. It's in every [snapshot](snapshots.md), and you can see it under [Data](data.md). Renaming or moving a file loses its times: find them again for that series.

## What viewers see {#what-viewers-see}

See [the player](../watch/player.md#skip-intro). In a watch party, only the host gets the button (guests follow the host).
