Role: Backend Developer
Company: Tidewell

## Posting
Tidewell makes rota software for care homes. You will own the services that publish shifts and send offers to staff. We need someone who can find out why a job is slow or why an offer went out twice, and who will look after what they ship. Java or Kotlin, PostgreSQL, message queues. Experience with Kotlin is important to us. Leeds or remote.

## Plan

Opening
  What is known about Tidewell: Managers in 400 care homes open Tidewell before the six o'clock handover to see who is on shift.
  The nearest thing I have done (Job: Developer at Harlow Freight, Mar 2023 – Present): Maintain four Java services on PostgreSQL, including the overnight parcel import that the first departures wait on

Point 1, for: find out why a job is slow
  Fact (Job: Developer at Harlow Freight, Mar 2023 – Present): Cut the overnight parcel import from 40 minutes to 6 by batching database writes, after timing each step, so it no longer overran the first departures
  Tell: The import was missing a deadline. Timing it came before changing it.

Point 2, for: message queues
  Fact (Own project, not a job: Kettle, stock counter for a community kitchen, 2025 [Java, RabbitMQ, SQLite]): Sustained 2,000 stock counts a minute in a load test, with repeated messages recognised and ignored
  Tell: Counts arrive through a queue, and one that arrives twice is ignored.

Story, to be told in full, for: why an offer went out twice
  Fact (In the applicant's own words): Customers at Harlow were getting two labels for one parcel. Everyone suspected the warehouse. A colleague and I compared the print log with the orders and saw the print service was retrying after a timeout, so I gave each request a key it could recognise.

Gap, to be said in one plain sentence: the applicant has not worked with Kotlin.

Closing
  Lives in Leeds; has 30 days' notice to give.
  The question: What happens when a shift changes after its offer has gone out?

=== LETTER ===

Managers in 400 care homes open Tidewell before the six o'clock handover to see who is on shift. At Harlow Freight I look after four Java services and the overnight parcel import, which the first lorries of the day wait for.

That import used to take 40 minutes, and the lorries were leaving before it had finished. I timed each step before changing anything, then batched the database writes. It came down to 6.

Labels gave us a stranger problem. Customers were getting two for one parcel, and everyone suspected the warehouse. A colleague and I put the print log next to the orders and saw the print service trying again after a timeout. I gave each request a key, so the service could tell a repeat from a new one.

Outside work I built Kettle, which counts stock for a community kitchen. Its counts arrive through a queue, and one that arrives twice is ignored. In a load test it took 2,000 a minute.

I have not worked with Kotlin. The four services at Harlow are in Java.

I live in Leeds and have a month's notice to give. I would like to hear what happens when a shift changes after its offer has gone out.
