// Package com calls Windows COM and Windows Runtime objects from Go without cgo: through their method tables, with
// the error each call returns named after it. It has nothing for other systems, whose packages do not import it.
package com
