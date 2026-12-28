//! One page of a list, with a cursor to the next.

use laravel::pagination::CursorPaginator;

const DEFAULT_SIZE: u64 = 20;
const MAX_SIZE: u64 = 100;

pub fn size(limit: Option<u64>) -> u64 {
    limit.unwrap_or(DEFAULT_SIZE).clamp(1, MAX_SIZE)
}

/// The rows, and the cursor of the page after them.
pub fn split<T>(page: CursorPaginator<T>) -> (Vec<T>, Option<String>) {
    let next = page.next_cursor();

    (page.into_items(), next)
}
