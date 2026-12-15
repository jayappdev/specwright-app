// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// the skills GitHubSkills finds in the preview
export const GH_SAMPLE = {
  "pdf-tools": {
    desc: "Fill, merge and split PDF files; extract their text and tables.",
    files: {
      "SKILL.md":
        "---\nname: pdf-tools\ndescription: Fill, merge and split PDF files; extract their text and tables.\n---\n\n# PDF tools\n\nUse scripts/extract.py to pull text out of a PDF.\n",
      "scripts/extract.py": "import sys\nprint(open(sys.argv[1], 'rb').read()[:100])\n",
      "reference.md": "# Reference\n\nForm fields, page ranges.\n",
    },
  },
  "release-notes": {
    desc: "Write release notes from merged pull requests, grouped by area.",
    files: {
      "SKILL.md":
        "---\nname: release-notes\ndescription: Write release notes from merged pull requests, grouped by area.\n---\n\n# Release notes\n\nGroup the changes by area; lead with what users notice.\n",
    },
  },
  "api-style": {
    desc: "Our REST API conventions: naming, errors, paging and versioning.",
    files: {
      "SKILL.md":
        "---\nname: api-style\ndescription: Our REST API conventions: naming, errors, paging and versioning.\n---\n\n# API style\n\nPlural nouns, kebab-case paths, RFC 7807 errors.\n",
      "examples/errors.json": '{ "type": "about:blank", "title": "Not found", "status": 404 }\n',
    },
  },
};
