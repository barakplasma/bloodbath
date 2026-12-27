// ---- ext/mcp: $mcp ----

/** MCP's types: the tools /mcp offers, each one REST endpoint, the requests they make, and skills. */
declare namespace mcp {
  /** The REST request a tool makes; a request transform may change it. */
  interface ToolRequest {
    method: string;
    path: string;
    query?: { [key: string]: string };
    body?: any;
    headers?: { [key: string]: string };
  }
  /** One MCP tool, mapped to one REST endpoint. */
  interface Endpoint {
    /** Tool name, e.g. "blog_publish_post". */
    name: string;
    title?: string;
    description: string;
    /** HTTP method of the endpoint. */
    method: string;
    /** Endpoint path; {name} parts come from the tool's arguments, the rest go to the JSON body. */
    path: string;
    /** JSON Schema of the tool's arguments. */
    inputSchema?: { [key: string]: any };
    /** JSON Schema of the tool's result. */
    outputSchema?: { [key: string]: any };
    /**
     * Roles that see the tool in tools/list; other callers don't (default: everyone). Every auth collection is a
     * role of the same name: ["users"] is a tool for users, ["_superusers"] one for superusers. Presentation, not
     * permission: the endpoint still decides.
     */
    roles?: string[];
    /** Hides the tool from everyone but superusers in tools/list; the same as roles: ["_superusers"]. */
    superuserOnly?: boolean;
    annotations?: {
      title?: string;
      readOnlyHint?: boolean;
      destructiveHint?: boolean;
      idempotentHint?: boolean;
      openWorldHint?: boolean;
    };
    /** Shapes the request (it can't change who the call runs as). Return nothing to keep the default. */
    request?: (c: { args: { [key: string]: any }; auth: core.Record | null; request: ToolRequest }) => ToolRequest | void;
    /** Shapes the result the model sees; throw for an error the model can read. */
    response?: (r: {
      args: { [key: string]: any };
      auth: core.Record | null;
      status: number;
      headers: { [key: string]: string };
      body: string;
      json: any;
      truncated: boolean;
    }) => any;
  }
  /** An Agent Skill (https://agentskills.io): a SKILL.md with instructions, and the files it refers to. */
  interface Skill {
    /** Up to 64 lowercase letters, digits and single hyphens. Default: the front matter of SKILL.md. */
    name?: string;
    /** What the skill does and when to use it, in up to 1024 characters. Default: the front matter of SKILL.md. */
    description?: string;
    /** The folder with SKILL.md, as an absolute path: `${__hooks}/blog/skill`. Give this or body. */
    path?: string;
    /** The text of SKILL.md, for a skill of one file. */
    body?: string;
    /**
     * Auth collections whose accounts get the skill; to others it doesn't exist (default: everyone who can connect, and
     * its name and description are in /llms.txt). ["_superusers"] is a skill for superusers.
     */
    roles?: string[];
  }
}

/**
 * The app's MCP server (`/mcp`): tools map to the app's own REST endpoints.
 *
 * ```js
 * $mcp.addEndpoint({ name: "blog_publish_post", description: "Publish a draft post.", method: "POST",
 *   path: "/api/blog/posts/{id}/publish", inputSchema: { type: "object", required: ["id"], properties: { id: { type: "string" } } } })
 * ```
 *
 * @group PocketOne
 */
declare var $mcp: {
  /** Declares a tool, at the top level of a pb_hooks file. Adding the same name again replaces it. */
  addEndpoint(def: mcp.Endpoint): void;
  /**
   * Hands an Agent Skill to the agents that connect, at the top level of a pb_hooks file. Adding the same name again
   * replaces it. Throws when the skill can't be read or isn't valid.
   *
   * ```js
   * $mcp.addSkill({ path: `${__hooks}/blog/skill` })
   * ```
   */
  addSkill(skill: mcp.Skill): void;
  /** Escapes a value for one {name} part of a tool's path. */
  pathValue(value: string): string;
  /** Adds text to the server's instructions for the model. */
  instructions(text: string): void;
  /** The names of every tool. */
  tools(): string[];
};
