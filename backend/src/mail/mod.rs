use laravel::mail::Mailable;

#[derive(Mailable)]
#[mail(subject = "Your Prelude Health verification code")]
pub struct VerificationOtpEmail {
    pub first_name: String,
    pub code: String,
    pub minutes: i64,
}
