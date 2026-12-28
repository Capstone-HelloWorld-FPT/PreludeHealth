use futures_util::StreamExt;
use laravel::http::sse::{Event, EventStream};
use laravel::prelude::*;

use crate::{DONE, UiMessageStream, VERSION_HEADER};

/// The server-sent events `useChat` reads. When the reader leaves, the response is dropped, and the
/// model call with it.
impl IntoResponse for UiMessageStream {
    fn into_response(self) -> Response {
        EventStream::new(self.map(|chunk| Event::message(Json(chunk))))
            .end_with(Event::message(DONE))
            .with_header(VERSION_HEADER.0, VERSION_HEADER.1)
            .into_response()
    }
}
