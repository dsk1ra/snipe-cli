# Cover letter notes

<!--
Optional. Copy to config/cover-letter.md and fill it in. `snipe cover` writes
from cv.md alone without it, and the letters sound like a CV for it.

Everything here is treated as fact, so write nothing you would not say in an
interview.
-->

## Stories

<!--
One per line, starting with "- ". Tell what happened in two or three sentences:
what was wrong, what you found, what you changed. Each letter uses the one
nearest to the posting.
-->

- Customers were getting two labels for one parcel, and everyone suspected the warehouse. I compared the print log with the orders and saw the print service was retrying after a timeout, so I gave each request a key it could recognise.
- When I took over the nightly import nobody could say why it was slow. I timed each step before changing anything, and it was one database write per row.

## In plain words

<!--
Your CV's lines, said the way you would say them across a table. A heading is
the employer or project, or a word of its name as cv.md has it. The lines under
it replace that job's CV lines in every letter, so cover all the ones you would
want mentioned. Jobs you leave out keep their CV lines.

This is what improves the local model's letters most. It copies the wording it is
shown.
-->

### Harlow Freight

- The overnight parcel import took 40 minutes. Grouped its database writes, and it took 6
- Built the label printing with one other developer, in Java. Asking for the same label twice prints it once
