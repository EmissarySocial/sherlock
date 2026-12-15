package activitypub

// acceptAnything is the Accept header of the one retry that follows a 406 Not Acceptable.
const acceptAnything = "*/*"

// contentTypeMaxLength is the most of a server's Content-Type header that an error message repeats
const contentTypeMaxLength = 64
