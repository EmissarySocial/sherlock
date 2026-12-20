package webpage

import "time"

// defaultTimeout is how long reading a page and loading the feeds it names may take, together
const defaultTimeout = 20 * time.Second

// maxFeeds is how many of a page's feeds are tried, in the order the page lists them
const maxFeeds = 3
