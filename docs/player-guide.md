# Play with kaeporal

This guide is for the player who joins. The host sends you two things: `kaeporal.exe` and an invite file
(`<your name>.kaeporal-invite`). Keep the invite private: it gives access to the host's game.

## What you need

- A Windows 10 or 11 PC with a graphics card that supports Vulkan 1.3.
- About 10 GB of free disk space.
- Your own dump of Ocarina of Time for Nintendo Switch 2, update v131072, as a `.nup` file.

## The first start

1. Put `kaeporal.exe` and the invite file in one folder, for example `Documents\kaeporal`.
2. Select the invite file and your `.nup` file together.
3. Drag the two files onto `kaeporal.exe`.
4. If Windows shows "Windows protected your PC", click **More info**, then **Run anyway**. Windows shows this once
   because kaeporal is not a signed program.
5. Answer the question about logs. Type `y` and push Enter to send your logs to the host. The logs help the host fix
   problems.
6. Wait. The first start builds the game from your dump. This takes 10 to 45 minutes.
7. When the game starts, start a new file.

NOTE: Do not move or delete your `.nup` file after the first start. The game reads its files from the `.nup`.

## Every next start

1. Double-click `kaeporal.exe`.
2. Wait for the game to start.

When the host starts a new game, Kaeporal installs it and builds again. A tool update can take several minutes.
Kaeporal keeps the old saves in `%LOCALAPPDATA%\kaeporal\previous-games`. Start a new file for the new game.

## When you stop playing

1. Close the game.
2. Read the last message in the kaeporal window.
3. Push Enter to close the window.

## If something goes wrong

1. Read the last message in the kaeporal window.
2. Tell the host what the message says.

If you agreed to send logs, the host already has your log.
