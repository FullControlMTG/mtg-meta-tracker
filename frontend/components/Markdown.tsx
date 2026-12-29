import ReactMarkdown, { type Components, type Options } from "react-markdown";
import type { Element, ElementContent, Root, Text } from "hast";
import { CardRefLink } from "@/components/CardRefLink";
import type { CardRef } from "@/lib/api";
import { remarkCardRefs } from "@/lib/markdown/cardRefs";
import { isAllowedImageUrl } from "@/lib/markdown/images";

// The one renderer for untrusted markdown. Every profile keeps the same safety floor:
// raw HTML is skipped (`skipHtml`, and deliberately no rehype-raw), and react-markdown's
// default urlTransform neutralises javascript: and other unsafe hrefs and srcs. Don't
// add rehype-raw, pass a custom urlTransform, or swap in an HTML-string renderer.
//
// - inline: a deck description. Bold, italic, inline code, links and `[[Card Name]]`
//   references (lib/markdown/cardRefs.ts) only, with no wrapping block: paragraphs and
//   any other block construct unwrap to their text, so the result can sit inside a
//   sentence or a <p>. An image is a link.
// - block: a deck primer. Adds lists, quotes, code blocks, rules and headings (shifted
//   down two levels so the page's h1/h2 stay on top). Scryfall images embed; any other
//   image is a link. Card references as in inline.
// - banner: an announcement banner, exactly as AnnouncementBanner always rendered it.
export type MarkdownProfile = "inline" | "block" | "banner";

interface MarkdownProps {
  source: string;
  profile: MarkdownProfile;
  // The deck's resolved card references (inline and block only). A `[[…]]` without a
  // matching entry renders unresolved.
  cardRefs?: CardRef[];
}

const INLINE_ELEMENTS = ["strong", "em", "code", "a"];
const BLOCK_ELEMENTS = [
  ...INLINE_ELEMENTS,
  "p",
  "br",
  "ul",
  "ol",
  "li",
  "blockquote",
  "pre",
  "hr",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "img",
];

// Images stay out to keep a banner small.
const BANNER_DISALLOWED = ["img"];

// A banner heading is just bold banner text: the page keeps its one h1, and a "# Hi"
// can't make the banner tall or out-rank the page's own headings.
const BannerHeading: Components["h1"] = ({ children }) => (
  <p className="announcement-banner-heading">{children}</p>
);
const BANNER_COMPONENTS: Components = {
  h1: BannerHeading,
  h2: BannerHeading,
  h3: BannerHeading,
  h4: BannerHeading,
  h5: BannerHeading,
  h6: BannerHeading,
};

// User links leave the site and carry no endorsement. A link the sanitizer emptied
// (javascript: and the like) becomes plain text rather than a link back to this page.
// A card reference arrives as an <a> marked data-card-ref by remarkCardRefs.
const UserLink: Components["a"] = ({ node, href, title, children }) => {
  if (node?.properties.dataCardRef) {
    const cardId = node.properties.dataCardId;
    return (
      <CardRefLink href={href} cardId={typeof cardId === "string" ? cardId : undefined}>
        {children}
      </CardRefLink>
    );
  }
  return href ? (
    <a href={href} title={title} target="_blank" rel="noopener noreferrer nofollow ugc">
      {children}
    </a>
  ) : (
    <span>{children}</span>
  );
};

const EmbeddedImage: Components["img"] = ({ src, alt }) => (
  // Not next/image: these are remote Scryfall files the image optimiser isn't set up for.
  <img src={src} alt={alt ?? ""} loading="lazy" className="markdown-img" />
);

// `#` → h3 … clamped at h6.
const H3: Components["h1"] = ({ children }) => <h3>{children}</h3>;
const H4: Components["h1"] = ({ children }) => <h4>{children}</h4>;
const H5: Components["h1"] = ({ children }) => <h5>{children}</h5>;
const H6: Components["h1"] = ({ children }) => <h6>{children}</h6>;

const INLINE_COMPONENTS: Components = { a: UserLink };
const BLOCK_COMPONENTS: Components = {
  a: UserLink,
  img: EmbeddedImage,
  h1: H3,
  h2: H4,
  h3: H5,
  h4: H6,
  h5: H6,
  h6: H6,
};

const text = (value: string): Text => ({ type: "text", value });

// Rewrites every image that may not embed into a link to its URL, labelled with its alt
// text or else the URL — or, inside a link already, into that label alone, so links
// never nest. It runs before react-markdown's element filter and URL sanitizer, so the
// new link's href is sanitised like any other.
function rehypeImageLinks(embed: boolean) {
  const walk = (parent: Root | Element, inLink: boolean) => {
    parent.children.forEach((child, i) => {
      if (child.type !== "element") return;
      if (child.tagName !== "img") {
        walk(child, inLink || child.tagName === "a");
        return;
      }
      const src = typeof child.properties.src === "string" ? child.properties.src : "";
      if (embed && isAllowedImageUrl(src)) return;
      const alt = typeof child.properties.alt === "string" ? child.properties.alt : "";
      const label = text(alt || src);
      const replacement: ElementContent = inLink
        ? label
        : { type: "element", tagName: "a", properties: { href: src }, children: [label] };
      parent.children[i] = replacement;
    });
  };
  return () => (tree: Root) => walk(tree, false);
}

// Every profile shares `skipHtml` and the default urlTransform; see the top of the file.
const PROFILES: Record<MarkdownProfile, Readonly<Options>> = {
  banner: { disallowedElements: BANNER_DISALLOWED, components: BANNER_COMPONENTS },
  inline: {
    allowedElements: INLINE_ELEMENTS,
    unwrapDisallowed: true,
    rehypePlugins: [rehypeImageLinks(false)],
    components: INLINE_COMPONENTS,
  },
  block: {
    allowedElements: BLOCK_ELEMENTS,
    unwrapDisallowed: true,
    rehypePlugins: [rehypeImageLinks(true)],
    components: BLOCK_COMPONENTS,
  },
};

export function Markdown({ source, profile, cardRefs }: MarkdownProps) {
  // Per render, not in PROFILES: the plugin closes over this deck's references.
  const remarkPlugins = profile === "banner" ? [] : [remarkCardRefs(cardRefs)];
  const rendered = (
    <ReactMarkdown {...PROFILES[profile]} remarkPlugins={remarkPlugins} skipHtml>
      {source}
    </ReactMarkdown>
  );
  return profile === "block" ? <div className="markdown">{rendered}</div> : rendered;
}
