# Slash

<!-- firehouse: top -->
![slash: all of it, from a terminal.](doc/media/banner.png)
<!-- /firehouse: top -->

Slash is all of it, from a terminal.

Open it beside [Slayer](https://github.com/slayer-engine/slayer). Walk about, ask
what a thing is, find an orca, find out what can be said to her, say it, and see
her drawn, and never leave the prompt.

![Slash opens, says what it can do, and turns a small scene round in the terminal.](doc/tutorials/media/01-slash.gif)

## Start

```sh
go install github.com/slayer-engine/slash/cmd/slash@latest
cd path/to/slayer
slash
```

It finds Slayer by looking upward for it, or by `SLAYER_CHECKOUT`. In every
folder it goes into, it tells you what the folder is.

## Ask for things by name

`taxa` is everything alive that the studio can make, as a tree that you walk
through as if it were folders.

```
> taxa search orca
taxa/vertebrates/mammals/whales/orca
> taxa orca --help
> taxa orca --seed 7 --pose spy-hop > orca.yaml
> preview orca.yaml
```

The third line is a scene with one orca in it, standing up out of the water to
look round, and Slayer has read it over before you see it. The fourth shows it
here in the terminal. <kbd>W</kbd> <kbd>A</kbd> <kbd>S</kbd> <kbd>D</kbd> go round
it.

## Say what you'd like changed

`rash` takes plain words, and a small model on your own machine makes one change
of them. One: code does the arithmetic, keeps it within what a body or a camera
can do, and checks that nothing else moved. What it can't check is whether that's
what you meant. That's for you to say, and `undo` is always there.

![Somebody asks rash to make the hips ten times wider, is refused, asks for something possible, and takes it back.](doc/tutorials/media/05-rash-edit.gif)

It can begin from nothing too. This is what a model on the same machine made of
*a fictional power station with two cooling towers*:

![A brick hall between two tall grey towers with a purple band, and a palm tree on either side.](doc/tutorials/media/17-rash-scenery.png)

## For your agent

While Slash is open it serves Taxa and the code over MCP, at an address it prints
when it starts. [How to connect](doc/slash-mcp.md)

## More

- [The tutorials](doc/tutorials/README.md): eighteen short recordings, each with
  the commands that are in it.
- [Sketch, refine and draw](doc/slash-render-workflow.md), and
  [checking code](doc/slash-code.md) from the same prompt.
- [How rash works](rash/README.md), and [with a model of your own](doc/rash-render-assistant.md).
- [The shell itself](cmd/slash/PACKAGE.md), command by command.
- [The rest of the studio](https://github.com/slayer-engine). Slash is a part of
  Slayer, a film studio made of words.

Slash writes nothing in the checkout by itself. `rm`, `mv` and `>` do here what
they do anywhere.

<!-- firehouse: bottom -->
![say it. shoot it. keep it.](doc/media/closing.png)
<!-- /firehouse: bottom -->
