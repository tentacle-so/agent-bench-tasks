/** A query that cannot be tokenized or parsed. `pos` is the 0-based offset in the query text. */
export class QuerySyntaxError extends Error {
  constructor(
    message: string,
    public readonly pos: number,
  ) {
    super(`${message} at ${pos}`);
    this.name = "QuerySyntaxError";
  }
}
