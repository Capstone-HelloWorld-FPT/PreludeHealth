fn main() {
    // The window and taskbar icon: GPUI loads icon resource 1 from the executable.
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() == Ok("windows") {
        embed_resource::compile("assets/app.rc", embed_resource::NONE)
            .manifest_optional()
            .expect("the app icon resource compiles");
    }
}
