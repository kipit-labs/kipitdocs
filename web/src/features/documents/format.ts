import { tagColors } from "@kipit-labs/kipitidy/tag-chips";

/** A tag's color: the same one everywhere, from its name. */
export const colorOf = (tag: string) => tagColors[[...tag.toLowerCase()].reduce((h, c) => (h * 31 + c.codePointAt(0)!) >>> 0, 0) % tagColors.length];

/** A YYYY-MM-DD day in the reader's words; noon, so no time zone moves it. English is
 * British, as in the date field. */
export const formatDate = (date: string, language: string) =>
  new Intl.DateTimeFormat(language === "en" ? "en-GB" : language, { dateStyle: "medium" }).format(new Date(`${date}T12:00`));

/** A search's snippet in parts, each with whether it is a match: the server puts matches between \x02 and \x03. */
export const matches = (snippet: string): [part: string, match: boolean][] =>
  snippet
    .split("\x02")
    .flatMap((p, i): [string, boolean][] => {
      if (i === 0) return [[p, false]];
      const [match, ...after] = p.split("\x03");
      return [[match, true], [after.join(""), false]];
    })
    .filter(([part]) => part);
