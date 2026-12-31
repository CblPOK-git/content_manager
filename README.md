# content_manager

Publishes an archive of a VK community to a Telegram channel: posts with their
media, and the comments under them.

This is a personal project for learning Go, and it is still in progress.

## What it does

- **Posts.** Text, photos, videos, audio, documents, GIFs, albums, polls, links,
  reposts and articles. Each post is sent as the simplest Telegram message that
  fits it. Long texts, reposts, articles and mixed media become
  [rich messages](https://core.telegram.org/bots/api#sendrichmessage).
- **Comments.** Sent by a second bot to the channel's discussion group, so they
  appear under the post. Threads stay together, replies answer the right
  comment, and deleted comments others replied to get a placeholder. The author
  is a hashtag: a tap finds all their comments.
- **No duplicates.** Every post is recorded in Postgres before it is sent. A send
  is retried only when Telegram has surely rejected it. If the outcome is
  unknown, the post or comment is marked so and left for a human to check.

## Commands

| Command | What it does | Database |
|---|---|---|
| `cmd/bot` | publishes the next post with its comments and exits; meant for a scheduler | yes |
| `cmd/preview_tg` | publishes one post with its comments, to see how it looks | no |
| `cmd/moderator` | sends a published post to the group of the moderators and saves the label they choose | yes |
| `cmd/dryrun` | renders the whole archive and prints statistics, sends nothing | no |
| `cmd/shrink` | re-encodes videos too big for a bot, in place; needs ffmpeg | no |

`preview_tg` takes `-id <VK post id>` or `-nr <index>`. With `-comment <VK comment id>`
it sends just that comment under the post, with `-no-comments` only the post.

`moderator` takes `-id <VK post id>`, `-msg <id of its message in the channel>`
and, for an album, `-count <number of messages>`; a queue of posts is not there
yet. The first label wins. Changing it takes two taps in different places, so a
dangerous post does not become a safe one by accident. Run one copy per bot.

## Try it without Telegram

You only need Go. This renders the small made-up export used by the tests:

```sh
go run ./cmd/dryrun -content internal/content/testdata/export
```

## Setup

You need Go (the version is in `go.mod`), Podman with Compose and
[goose](https://github.com/pressly/goose).

1. Create a bot with [@BotFather](https://t.me/BotFather) and make it an admin of
   your channel.
2. For comments, link a discussion group to the channel, create a second bot and
   make it an admin of the group. Otherwise it does not see the posts forwarded
   there.
3. Copy `.env.example` to `.env` and fill it in:

   | Variable | |
   |---|---|
   | `TELEGRAM_PUBLISHER_TOKEN` | token of the bot that posts |
   | `TELEGRAM_CHANNEL_ID` | id of the channel |
   | `DATABASE_URL` | Postgres address; the example matches `compose.yaml` |
   | `CONTENT_ROOT` | path to the export, `content` by default |
   | `MODERATION_CONFIG` | path to the moderation config, `moderation_config.json` by default |
   | `TELEGRAM_COMMENTER_TOKEN` | token of the bot that comments, optional |
   | `TELEGRAM_COMMENTS_CHAT_ID` | id of the discussion group, optional |
   | `TELEGRAM_MODERATORS_CHAT_ID` | id of the group where the moderators label posts, optional |

4. For moderation, copy `moderation_config.example.json` to `moderation_config.json` and list
   your own labels: `title` is what the button says, `key` is what the database
   stores. Titles can change at any time; keys should not once posts are labelled.
   `edit_days` is for how long a label can be changed, 0 for no limit.
   Create a group for the moderators and add the publisher bot to it: everybody in the
   group can label.
5. Start the database, create the tables and publish the first post:

   ```sh
   make db-up
   make migrate
   go run ./cmd/bot
   ```

## Export format

The tool that downloads a community from VK is not part of this repository. The
export it makes is a folder:

```
manifest.json            whose wall it is; posts: date, likes, attachments, repost
posts/<id>/              text.txt, repost.txt and media of a post
comments.json            comments by post id
comments/<id>/           media of a comment
groups.json              names of comment authors
```

Commenters are numbers, not VK ids. See
[`internal/content/testdata/export`](internal/content/testdata/export) for an
example, and the types in [`internal/content`](internal/content) for the fields.

## Code

```
internal/content     reads the export
internal/vkmarkup    converts VK wiki markup, escapes Telegram markdown
internal/article     parses exported VK articles
internal/mp4         reads the frame size and the length of a video
internal/render      turns posts and comments into messages, knows nothing of the network
internal/telegram    sends messages, retries, finds a post's copy in the group, shows moderation cards
internal/moderation  labels from the config file, what the buttons of a card do
internal/publisher   picks the next post and tracks its state; what sends and stores is behind interfaces
internal/sleep       a pause that can be interrupted
internal/storage     Postgres: pgx and code generated by sqlc
```

## Tests

```sh
go test ./...
```

The storage tests need a migrated database and are skipped without
`DATABASE_URL`:

```sh
DATABASE_URL='postgres://app:app@localhost:5432/content_manager?sslmode=disable' go test ./internal/storage/
```
