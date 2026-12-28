# Marks of the connected services

What the Blood app shows for GitHub, Jira and Linear, and for the kinds of GitHub items.

| File | From | Rules that matter here |
|---|---|---|
| `github.svg` | `mark-github` of `@primer/octicons` 19.44.0 | [Logo page](https://brand.github.com/foundations/logo): only black or white, no added elements, no changes |
| `jira.svg` | `@atlaskit/logo` 23.4.1, Atlassian's own tile | [Trademarks](https://www.atlassian.com/legal/trademark): may say what an app works with; only the size may change. [Logos](https://atlassian.design/foundations/logos): no second container, keep the corners |
| Todoist's | Simple Icons 16.42.0, from doist.com/press; only in the code | |
| `linear.svg` | Simple Icons 16.42.0, from linear.app | [Brand page](https://linear.app/brand): don't alter it or combine it with other graphics; a "chip" with rounded corners is fine |
| `git-pull-request.svg`, `issue-opened.svg`, `code-review.svg`, `git-merge.svg` | `@primer/octicons` 19.44.0 (MIT) | These are ordinary icons, so they can take any color |

So a pull request or an issue is never drawn on a logo: its sign stands before the words beside it.

In the app: `blood/screens/service_marks.blood`. GitHub's tile is white in the dark. The Blood theme has no other colors, so
there all logos are black and white, as Linear prefers and Atlassian's neutral logos are. The two signs are drawn with the app's own lines
(`pullRequest` and `issue` in `icon_paths.blood`), after the ones here.
