// The signed-in player's record of having seen their blitz game, which clears what their menu counts.
package httpapi

import "context"

// PostMyBlitzSeen records now as when the signed-in player last saw their blitz game.
func (s *server) PostMyBlitzSeen(ctx context.Context, _ PostMyBlitzSeenRequestObject) (PostMyBlitzSeenResponseObject, error) {
	if _, err := accountFrom(ctx); err != nil {
		return nil, err
	}
	hash, _ := ctx.Value(sessionKey{}).([]byte)
	if err := s.signIns.MarkBlitzSeen(ctx, hash, s.now().UTC()); err != nil {
		return nil, err
	}
	return PostMyBlitzSeen204Response{}, nil
}
