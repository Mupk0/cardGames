import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsproto/messages.gen";
import { hideBeatenCards } from "./gameUi/beatenCards";
import { forgetPlayer } from "./gameUi/gameResult";
import { resetSliceCache } from "./gameUi/sliceCache";
import { closeHistory } from "./history";
import { closeLeaderboard } from "./leaderboard";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { batch, emptyGameState, session, setState, state } from "./state";
import { stopGameTimer } from "./timers";
import { clearAccessTokenRefreshSchedule } from "./tokens";
import { log } from "./utils";
import { closeWatchList } from "./watch";

/** Ends the session in this tab only (see signOut in ./auth for the logout button). */
export function logout(isExpired = false) {
    clearAccessTokenRefreshSchedule();
    setState({ sessionExpired: true });
    // An expired connection may be closed already
    if (!isExpired) sendMessage({ type: CLIENT_MESSAGE_TYPES.LEAVE_LOBBY });

    const { socket } = state;
    batch(() => {
        forgetPlayer();
        hideBeatenCards();
        setState({
            socket: null,
            connected: false,
            authToken: "",
            playerId: "",
            username: "",
            gameState: emptyGameState(),
            isSearchingForGame: false,
            invite: null,
            rematch: null,
            lobby: null,
        });
    });
    // The next player's game is drawn from scratch, even if it looks the same
    resetSliceCache();
    stopGameTimer();
    closeHistory();
    closeLeaderboard();
    closeWatchList();
    socket?.close();
    session.clear();
    log(t("journal.loggedOut"));

    // Show appropriate message based on logout reason
    if (isExpired) {
        showWarning(t("auth.sessionExpired"));
    }
}
