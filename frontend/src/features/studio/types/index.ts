/** What Prelude Studio puts in the link it opens to sign in. */
export interface StudioAuthorizationRequest {
  /** The port the Studio listens on, at 127.0.0.1. */
  port: number
  state: string
  code_challenge: string
}
