package activitypub

// acceptAnything is the Accept header of the one retry that follows a 406 Not Acceptable.
const acceptAnything = "*/*"

// contentTypeHeader is the HTTP header that names the media type of a response
const contentTypeHeader = "Content-Type"

// contentTypeMaxLength is the most of a server's Content-Type header that an error message repeats
const contentTypeMaxLength = 64
