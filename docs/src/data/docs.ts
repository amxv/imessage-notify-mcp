export const siteConfig = {
  name: "imessage-notify-mcp",
  strapline: "Let agents text you on iMessage",
  description:
    "A remote MCP server with one tool that texts you on iMessage through Linq, protected by keymaster OAuth and hosted on Vercel.",
  repoUrl: "https://github.com/amxv/imessage-notify-mcp",
  accentColor: "#0369a1",
  accentColorDark: "#38bdf8",
  footerSections: [
    {
      title: "imessage-notify-mcp",
      text: "One MCP tool, Send iMessage, for agents in ChatGPT and Claude."
    },
    {
      title: "How it works",
      text: "Stateless MCP over HTTP on Vercel, keymaster OAuth, and the Linq Partner API for delivery."
    },
    {
      title: "Repository",
      linkPrefix: "Source: ",
      linkHref: "https://github.com/amxv/imessage-notify-mcp",
      linkLabel: "github.com/amxv/imessage-notify-mcp"
    }
  ]
} as const;

export const docCategories = ["Start", "Reference", "Design", "Operations"] as const;

export const primaryNav = [
  { href: "/", label: "Overview" },
  { href: "/docs", label: "Docs" },
  { href: siteConfig.repoUrl, label: "GitHub", external: true }
];
