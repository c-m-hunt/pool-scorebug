import { Col, Container, Row } from "react-bootstrap";
import { Match as MatchProps } from "../../types";

export const Match = (match: MatchProps) => {
	return (
		<Container className="match">
			<Row className="match-title">
				<Col xs={8}>{match.homeTeam}</Col>
				<Col xs={4} className="score">{match.homeScore}</Col>
			</Row>
			<Row className="match-title">
				<Col xs={8}>{match.awayTeam}</Col>
				<Col xs={4} className="score">{match.awayScore}</Col>
			</Row>
		</Container>
	);
};
