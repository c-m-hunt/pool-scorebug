import { Col, Container, Row } from "react-bootstrap";
import { Game as GameProps } from "../../types";
import { getHomeAndAwayColourClasses } from "../../utils";

export const Game = (game: GameProps) => {

	let cssClass = game.live ? "live" : "";

	let [homeColour, awayColour] = game.live ? getHomeAndAwayColourClasses(game.homeColour) : ["", ""];

	return (
		<Container className="game">
			<Row className={cssClass + " " + homeColour}>
				<Col xs={8}>{game.homePlayer}</Col>
				<Col xs={4} className="score">{game.homeScore}</Col>
			</Row>
			<Row className={cssClass + " " + awayColour}>
				<Col xs={8}>{game.awayPlayer}</Col>
				<Col xs={4} className="score">{game.awayScore}</Col>
			</Row>
		</Container>
	);
};
