# Accounts

## Vocabulary and aggregate

A `User` has a `UserID`, an `Email`, a redacted `PasswordHash`, a `Role` and a `UserStatus`. Registration creates an active customer. Disabling the same user twice fails. Only an administrator can change an administrator's role. Staff can promote a customer to staff. Customers cannot grant roles.

## Use cases

| Use case | Preconditions | Result |
|---|---|---|
| `RegisterUser` | Valid email, password meets policy and email is available | Hash the password and insert the user. |
| `LogIn` | Active account and matching password | Return the user ID. Unknown accounts, disabled users and wrong passwords all return invalid credentials. |
| `ChangePassword` | Actor verifies current password and supplies a valid replacement | Update the hash only if it still matches the original hash. |
| `GrantRole` | Authorized actor and permitted delegation | Update the role only if it still matches the original role. |

## Events and consumers

The model writes account changes directly through `UserRepository` and emits no events.
